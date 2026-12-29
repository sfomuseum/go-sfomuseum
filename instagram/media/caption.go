package media

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/neurosnap/sentences"
	"github.com/sfomuseum/go-sfomuseum/v2/instagram/data"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

var re_hashtag *regexp.Regexp
var re_separator *regexp.Regexp
var re_newlines *regexp.Regexp

var tokenizer *sentences.DefaultSentenceTokenizer

func init() {

	re_hashtag = regexp.MustCompile(`.*(((?:#|@)([^#@\s]+)\s?)+)$`)
	re_separator = regexp.MustCompile(`(\.?\n\.)+$`)
	re_newlines = regexp.MustCompile(`\n`)

	training, err := sentences.LoadTraining(data.English)

	if err != nil {
		panic(err)
	}

	tokenizer = sentences.NewSentenceTokenizer(training)
}

// Caption represents a parsed Instagram post caption.
type Caption struct {
	// Body is the caption text with trailing hashtags, user mentions, and separators removed.
	Body string `json:"body"`
	// Excerpt is the first sentence extracted from Body.
	Excerpt string `json:"excerpt"`
	// Hashtags is the list of hashtags extracted from the end of the caption.
	Hashtags []string `json:"hashtags"`
	// Users is the list of user mentions extracted from the end of the caption.
	Users []string `json:"users"`
}

// ExpandCaption parses the "caption" JSON string property in 'body' using ParseCaption
// and replaces it with the resulting structured Caption object.
func ExpandCaption(ctx context.Context, body []byte) ([]byte, error) {

	caption_rsp := gjson.GetBytes(body, "caption")

	if !caption_rsp.Exists() {
		return nil, errors.New("Missing caption")
	}

	str_caption := caption_rsp.String()

	caption, err := ParseCaption(ctx, str_caption)

	if err != nil {
		return nil, err
	}

	body, err = sjson.SetBytes(body, "caption", caption)

	if err != nil {
		return nil, err
	}

	return body, nil
}

// ParseCaption parses an Instagram caption string into a Caption struct containing
// the cleaned body text, first-sentence excerpt, trailing hashtags, and user mentions.
func ParseCaption(ctx context.Context, body string) (*Caption, error) {

	m := re_hashtag.FindStringSubmatch(body)

	str_hashtags := ""

	hashtags := make([]string, 0)
	users := make([]string, 0)

	if len(m) > 0 {

		str_hashtags = m[0]

		trim_hashtags := strings.TrimSpace(str_hashtags)

		for tag := range strings.SplitSeq(trim_hashtags, " ") {

			if strings.HasPrefix(tag, "#") {
				tag = strings.Replace(tag, "#", "", 1)
				tag = strings.TrimSpace(tag)

				if tag != "" {
					hashtags = append(hashtags, tag)
				}

			} else if strings.HasPrefix(tag, "@") {

				tag = strings.Replace(tag, "@", "", 1)
				tag = strings.TrimSpace(tag)

				if tag != "" {
					users = append(users, tag)
				}

			} else {
				// this should never happen
			}
		}
	}

	if str_hashtags != "" {
		body = strings.Replace(body, str_hashtags, "", 1)
	}

	body = strings.TrimSpace(body)

	body = re_separator.ReplaceAllString(body, "")
	body = re_newlines.ReplaceAllString(body, " ")

	caption := &Caption{
		Body:     body,
		Hashtags: hashtags,
		Users:    users,
	}

	sentences := tokenizer.Tokenize(body)

	if len(sentences) >= 1 {
		caption.Excerpt = sentences[0].Text
	}

	return caption, nil
}
