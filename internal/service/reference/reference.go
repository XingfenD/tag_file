// Package reference combines a free-form lookup with explicit identity constraints.
package reference

import "strconv"

type Selector struct {
	Text string
	Name string
	ID   uint
}

// NumericID ignores overflow so even a long string of digits remains a valid name.
func (s Selector) NumericID() uint {
	n, err := strconv.ParseUint(s.Text, 10, 63)
	if err != nil || uint64(uint(n)) != n {
		return 0
	}
	return uint(n)
}

func (s Selector) Matches(id uint, name string) bool {
	return id != 0 && (s.ID == 0 || id == s.ID) && (s.Name == "" || name == s.Name) &&
		(s.Text == "" || s.Text == name || s.NumericID() == id)
}

func (s Selector) Label() string {
	if s.Text != "" {
		return s.Text
	}
	return s.Name
}
