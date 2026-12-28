package archive

func addPlanFileSize(current, size, limit uint64) (uint64, bool) {
	if size > limit-current {
		return current, false
	}
	return current + size, true
}

// PlanReport summarizes a Pack operation without writing archive bytes.
type PlanReport struct {
	Entries   int    `json:"entries"`
	Files     int    `json:"files"`
	Dirs      int    `json:"dirs"`
	TotalSize uint64 `json:"total_size"`
}

// Plan returns limits-checked entry and size estimates for roots.
func Plan(roots []string, opts Options) (PlanReport, error) {
	if len(roots) == 0 {
		return PlanReport{}, ErrInvalidOption
	}
	o, err := opts.normalized()
	if err != nil {
		return PlanReport{}, err
	}
	items, err := collectPackItems(roots, o)
	if err != nil {
		return PlanReport{}, err
	}
	var r PlanReport
	for i := range items {
		e := items[i].entry
		r.Entries++
		if e.IsDir {
			r.Dirs++
		} else {
			r.Files++
			total, ok := addPlanFileSize(r.TotalSize, e.Size, o.MaxTotalSize)
			if !ok {
				return r, ErrLimit
			}
			r.TotalSize = total
		}
	}
	if r.Entries > o.MaxEntries {
		return r, ErrLimit
	}
	if r.TotalSize > o.MaxTotalSize {
		return r, ErrLimit
	}
	return r, nil
}
