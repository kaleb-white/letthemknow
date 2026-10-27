package models

type set struct {
	members map[string]struct{}
}

func NewSet() set {
	s := set{}
	s.members = make(map[string]struct{})
	return s
}

func (s *set) Add(key string) {
	s.members[key] = struct{}{}
}

func (s *set) Delete(key string) {
	delete(s.members, key)
}

func (s *set) Has(key string) bool {
	_, ok := s.members[key]
	return ok
}

func (s *set) Size() int {
	return len(s.members)
}

func (s *set) Members() map[string]struct{} {
	return s.members
}
