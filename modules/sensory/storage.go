package sensory

import (
	"brain/pkg/cortex"
)

type LocalMemory struct {
	base *cortex.BaseCortex
}

func NewLocalMemory(base *cortex.BaseCortex) *LocalMemory {
	return &LocalMemory{base: base}
}

func (m *LocalMemory) Store(id string, data []byte) error {
	return m.base.LocalStore(id, data)
}

func (m *LocalMemory) Get(id string) ([]byte, error) {
	return m.base.LocalRetrieve(id)
}
