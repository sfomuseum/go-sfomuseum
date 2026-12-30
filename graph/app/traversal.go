package app

func (app *snapshot) visibleIDs(center_id int64, depth int, children []*Record) map[int64]bool {

	visible := make(map[int64]bool)

	type queue_item struct {
		id   int64
		dist int
	}

	queue := []queue_item{{id: center_id, dist: 0}}
	visible[center_id] = true
	for _, child := range children {
		if !visible[child.ID] {
			visible[child.ID] = true
			queue = append(queue, queue_item{id: child.ID, dist: 1})
		}
	}

	for len(queue) > 0 {
		item := queue[0]
		queue = queue[1:]

		if item.dist >= depth {
			continue
		}

		rec, ok := app.records[item.id]

		if !ok {
			continue
		}

		neighbors := make([]int64, 0)

		if rec.ParentID != nil && *rec.ParentID >= 0 {
			neighbors = append(neighbors, *rec.ParentID)
		}

		for _, id := range rec.Supersedes {
			neighbors = append(neighbors, id)
		}

		for _, id := range rec.SupersededBy {
			neighbors = append(neighbors, id)
		}

		for _, next_id := range neighbors {
			if !visible[next_id] {
				visible[next_id] = true
				queue = append(queue, queue_item{id: next_id, dist: item.dist + 1})
			}
		}
	}

	// Walk wof:parent_id upward for every visible node so parallel lineages
	// (such as superseded terminals and concourses) always connect all the way
	// up to the configured boundary. The edge pass below automatically draws
	// parent and supersession edges between all visible nodes.
	parent_queue := make([]int64, 0, len(visible))

	for id := range visible {
		parent_queue = append(parent_queue, id)
	}

	for len(parent_queue) > 0 {
		id := parent_queue[0]
		parent_queue = parent_queue[1:]

		rec, ok := app.records[id]

		if !ok || rec.ParentID == nil || *rec.ParentID < 0 {
			continue
		}

		if app.stopAtParent != nil && app.stopAtParent(rec) {
			continue
		}

		if visible[*rec.ParentID] {
			continue
		}

		visible[*rec.ParentID] = true
		parent_queue = append(parent_queue, *rec.ParentID)
	}
	return visible
}
