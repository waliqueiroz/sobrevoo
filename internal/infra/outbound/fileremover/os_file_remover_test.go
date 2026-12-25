package fileremover_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/waliqueiroz/sobrevoo/internal/infra/outbound/fileremover"
)

func Test_FileRemover_Remove(t *testing.T) {
	t.Run("should delete the file", func(t *testing.T) {
		// given
		path := filepath.Join(t.TempDir(), "itaquara.mbtiles")
		require.NoError(t, os.WriteFile(path, []byte("data"), 0o644))

		// when
		err := fileremover.NewOS().Remove(path)

		// then
		require.NoError(t, err)
		assert.NoFileExists(t, path)
	})

	t.Run("should accept a file that is already gone", func(t *testing.T) {
		// given
		path := filepath.Join(t.TempDir(), "gone.mbtiles")

		// when
		err := fileremover.NewOS().Remove(path)

		// then
		assert.NoError(t, err)
	})
}
