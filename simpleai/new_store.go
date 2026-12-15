package simpleai

// NewStore creates the store backing the mock, holding the default workspace.
func NewStore() *MemoryStore {
	return NewMemoryStore()
}
