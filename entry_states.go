package main

import "strings"

var avStatePriority = map[string]int{"clear": 1, "review": 2, "incomplete": 3, "test": 4, "blocked": 5}

func buildEntryStates(files []avFile, complete bool) map[string]string {
	result := make(map[string]string, len(files))
	put := func(name, state string) {
		if avStatePriority[state] > avStatePriority[result[name]] {
			result[name] = state
		}
	}
	for _, f := range files {
		state := f.State
		if !complete && (state == "clear" || state == "review") {
			state = "incomplete"
		}
		// Aggregate real directory ancestors and nested container ancestors, not
		// byte-prefix neighbours ("a" must not inherit the state of "ab").
		name := f.Path
		put(name, state)
		for i := 0; i < len(name); i++ {
			if name[i] == '/' {
				ancestor := name[:i]
				ancestor = strings.TrimSuffix(ancestor, "!")
				put(ancestor, state)
			}
		}
	}
	return result
}
