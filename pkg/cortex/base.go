package cortex

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"brain/pkg/storage"
	"brain/pkg/types"
)

// BaseCortex defines the autonomous infrastructure for every module.
// Each module has its own local compressed storage and logic.
type BaseCortex struct {
	ModuleID types.ModuleID
	Memory   *storage.ZstdCodec
	DataDir  string
	Logger   *slog.Logger

	statusMu   sync.RWMutex
	healthy    bool
	lastError  string
	processed  uint64
	failures   uint64
	lastActive time.Time
}

func NewBaseCortex(id types.ModuleID, baseDir string, logger *slog.Logger) (*BaseCortex, error) {
	codec, err := storage.NewZstdCodec()
	if err != nil {
		return nil, err
	}

	dir := filepath.Join(baseDir, string(id))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	return &BaseCortex{
		ModuleID:   id,
		Memory:     codec,
		DataDir:    dir,
		Logger:     logger,
		healthy:    true,
		lastActive: time.Now(),
	}, nil
}

// LocalStore saves a module-specific experience.
func (b *BaseCortex) LocalStore(id string, data []byte) error {
	compressed, err := b.Memory.Compress(data)
	if err != nil {
		return err
	}
	path := filepath.Join(b.DataDir, id+".zstd")
	return os.WriteFile(path, compressed, 0644)
}

// LocalRetrieve fetches a module-specific experience.
func (b *BaseCortex) LocalRetrieve(id string) ([]byte, error) {
	path := filepath.Join(b.DataDir, id+".zstd")
	compressed, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return b.Memory.Decompress(compressed)
}

func (b *BaseCortex) Log(msg string, args ...any) {
	b.Logger.Info(fmt.Sprintf("[%s] %s", b.ModuleID, msg), args...)
}

func (b *BaseCortex) MarkHealthy() {
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	b.healthy = true
	b.lastError = ""
	b.processed++
	b.lastActive = time.Now()
}

func (b *BaseCortex) MarkFailure(err error) {
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	b.healthy = false
	b.failures++
	b.lastActive = time.Now()
	if err != nil {
		b.lastError = err.Error()
	}
}

func (b *BaseCortex) Health() bool {
	b.statusMu.RLock()
	defer b.statusMu.RUnlock()
	return b.healthy
}

func (b *BaseCortex) ResetState() {
	b.statusMu.Lock()
	defer b.statusMu.Unlock()
	b.healthy = true
	b.lastError = ""
	b.processed = 0
	b.failures = 0
	b.lastActive = time.Now()
}
