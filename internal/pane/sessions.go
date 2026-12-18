package pane

// ID remains stable when a leaf becomes a split and its session moves to a child.
// Zero is reserved for split nodes and pages without a terminal.
type ID uint64

// Sessions belongs to a window. The tree stores only IDs so that closing a
// process and removing a pane can be coordinated by the window.
type Sessions[T any] struct {
	next ID
	live map[ID]T
}

func (s *Sessions[T]) Add(value T) ID {
	if s.live == nil {
		s.live = make(map[ID]T)
	}
	s.next++
	s.live[s.next] = value
	return s.next
}

func (s *Sessions[T]) Get(id ID) T { return s.live[id] }

func (s *Sessions[T]) Take(id ID) T { value := s.live[id]; delete(s.live, id); return value }

func (s *Sessions[T]) All(tab *Tab) []T {
	var result []T
	tab.Root.each(func(n *Node) {
		if value, ok := s.live[n.ID]; ok {
			result = append(result, value)
		}
	})
	return result
}
