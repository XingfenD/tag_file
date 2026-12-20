package tagtree

// BreakCycles detaches the parent edge of the smallest id in every cycle so the
// remaining edges form a forest; only each detached node becomes a temporary root.
// It returns the detached ids; each id is visited at most once.
func BreakCycles(parent map[uint]uint, ids []uint) []uint {
	done := make(map[uint]bool, len(ids))
	var broken []uint
	for _, start := range ids {
		if done[start] {
			continue
		}
		var path []uint
		pos := make(map[uint]int)
		cur := start
		for {
			if done[cur] {
				break
			}
			if p, seen := pos[cur]; seen {
				minID := path[p]
				for _, n := range path[p+1:] {
					if n < minID {
						minID = n
					}
				}
				delete(parent, minID)
				broken = append(broken, minID)
				break
			}
			pos[cur] = len(path)
			path = append(path, cur)
			next, ok := parent[cur]
			if !ok {
				break
			}
			cur = next
		}
		for _, n := range path {
			done[n] = true
		}
	}
	return broken
}
