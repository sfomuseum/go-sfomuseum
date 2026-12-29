package walk

import (
	"context"
	"encoding/json/v2"
	"io"
	_ "log"
	"sync"

	"github.com/aaronland/go-json-query"
	"github.com/sfomuseum/go-sfomuseum/v2/instagram/media"
)

// WalkOptions configures channel-based iteration over an Instagram media archive in WalkMedia.
type WalkOptions struct {
	// MediaChannel receives JSON-encoded Photo records from the archive.
	MediaChannel chan []byte
	// ErrorChannel receives any errors encountered while decoding, marshaling, or filtering records.
	ErrorChannel chan error
	// DoneChannel receives true when WalkMedia finishes processing the archive.
	DoneChannel chan bool
	// QuerySet optionally filters which Photo records are sent to MediaChannel.
	QuerySet *query.QuerySet
}

// WalkWithCallbackOptions configures callback-based iteration over an Instagram media archive in WalkMediaWithCallback.
type WalkWithCallbackOptions struct {
	// Callback is invoked concurrently for each matching Photo record.
	Callback WalkMediaCallbackFunc
	// QuerySet optionally filters which Photo records are passed to Callback.
	QuerySet *query.QuerySet
}

// WalkMediaCallbackFunc is a callback function invoked for each matching JSON-encoded Photo record.
type WalkMediaCallbackFunc func(ctx context.Context, media []byte) error

// WalkMediaWithCallback decodes an Instagram media archive from 'media_fh' and invokes
// opts.Callback concurrently for each Photo matching opts.QuerySet.
func WalkMediaWithCallback(ctx context.Context, opts *WalkWithCallbackOptions, media_fh io.Reader) error {

	walk_ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	err_ch := make(chan error, 1)
	media_ch := make(chan []byte)
	done_ch := make(chan bool, 1)

	walk_opts := &WalkOptions{
		DoneChannel:  done_ch,
		ErrorChannel: err_ch,
		MediaChannel: media_ch,
		QuerySet:     opts.QuerySet,
	}

	go WalkMedia(walk_ctx, walk_opts, media_fh)

	walking := true
	wg := new(sync.WaitGroup)
	cb_done := make(chan struct{})
	waiting_callbacks := false

	for {
		if !walking && !waiting_callbacks {
			waiting_callbacks = true

			go func() {
				wg.Wait()
				close(cb_done)
			}()
		}

		select {
		case <-done_ch:
			walking = false
		case <-cb_done:
			return nil
		case err := <-err_ch:
			cancel()
			return err
		case body := <-media_ch:

			wg.Add(1)

			go func(body []byte) {

				defer wg.Done()

				err := opts.Callback(walk_ctx, body)

				if err != nil {
					select {
					case err_ch <- err:
					case <-walk_ctx.Done():
					}
				}

			}(body)
		}
	}
}

// WalkMedia decodes an Instagram media archive from 'media_fh' and emits each Photo
// matching opts.QuerySet as JSON on opts.MediaChannel. It sends any errors to
// opts.ErrorChannel and signals completion on opts.DoneChannel.
func WalkMedia(ctx context.Context, opts *WalkOptions, media_fh io.Reader) {

	defer func() {
		opts.DoneChannel <- true
	}()

	var archive media.Archive

	err := json.UnmarshalRead(media_fh, &archive)

	if err != nil {
		select {
		case opts.ErrorChannel <- err:
		case <-ctx.Done():
		}
		return
	}

	for _, ph := range archive.Photos {

		select {
		case <-ctx.Done():
			return
		default:
			// pass
		}

		ph_body, err := json.Marshal(ph)

		if err != nil {
			select {
			case opts.ErrorChannel <- err:
			case <-ctx.Done():
				return
			}
			continue
		}

		if opts.QuerySet != nil {

			matches, err := query.Matches(ctx, opts.QuerySet, ph_body)

			if err != nil {
				select {
				case opts.ErrorChannel <- err:
				case <-ctx.Done():
					return
				}
				continue
			}

			if !matches {
				continue
			}
		}

		select {
		case opts.MediaChannel <- ph_body:
		case <-ctx.Done():
			return
		}
	}

}
