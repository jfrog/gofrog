package unarchive

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestUnarchive(t *testing.T) {
	tests := []string{"zip", "tar", "tar.gz"}
	uarchiver := Unarchiver{}
	for _, extension := range tests {
		t.Run(extension, func(t *testing.T) {
			// Create temp directory
			tmpDir := t.TempDir()

			// Run unarchive on archive created on Unix
			err := runUnarchive(t, uarchiver, "unix."+extension, "archives", filepath.Join(tmpDir, "unix"))
			assert.NoError(t, err)
			assert.FileExists(t, filepath.Join(tmpDir, "unix", "link"))
			assert.FileExists(t, filepath.Join(tmpDir, "unix", "dir", "file"))

			// Run unarchive on archive created on Windows
			err = runUnarchive(t, uarchiver, "win."+extension, "archives", filepath.Join(tmpDir, "win"))
			assert.NoError(t, err)
			assert.FileExists(t, filepath.Join(tmpDir, "win", "link.lnk"))
			assert.FileExists(t, filepath.Join(tmpDir, "win", "dir", "file.txt"))
		})
	}
}

var unarchiveSymlinksCases = []struct {
	prefix        string
	expectedFiles []string
}{
	{prefix: "softlink-rel", expectedFiles: []string{filepath.Join("softlink-rel", "a", "softlink-rel"), filepath.Join("softlink-rel", "b", "c", "d", "file")}},
	{prefix: "softlink-cousin", expectedFiles: []string{filepath.Join("a", "b", "softlink-cousin"), filepath.Join("a", "c", "d")}},
	{prefix: "softlink-uncle-file", expectedFiles: []string{filepath.Join("a", "b", "softlink-uncle"), filepath.Join("a", "c")}},
}

func TestUnarchiveSymlink(t *testing.T) {
	testExtensions := []string{"zip", "tar", "tar.gz"}
	uarchiver := Unarchiver{}
	for _, extension := range testExtensions {
		t.Run(extension, func(t *testing.T) {
			for _, testCase := range unarchiveSymlinksCases {
				t.Run(testCase.prefix, func(t *testing.T) {
					// Create temp directory
					tmpDir := t.TempDir()

					// Run unarchive
					err := runUnarchive(t, uarchiver, testCase.prefix+"."+extension, "archives", tmpDir)
					assert.NoError(t, err)

					// Assert the all expected files were extracted
					for _, expectedFiles := range testCase.expectedFiles {
						assert.FileExists(t, filepath.Join(tmpDir, expectedFiles))
					}
				})
			}
		})
	}
}

func TestUnarchiveZipSlip(t *testing.T) {
	tests := []struct {
		testType    string
		archives    []string
		errorSuffix string
	}{
		{"rel", []string{"zip", "tar", "tar.gz"}, "illegal path in archive: '../file'"},
		{"abs", []string{"tar", "tar.gz"}, "illegal path in archive: '/tmp/bla/file'"},
		{"softlink-abs", []string{"zip", "tar", "tar.gz"}, "illegal link path in archive: '/tmp/bla/file'"},
		{"softlink-rel", []string{"zip", "tar", "tar.gz"}, "illegal link path in archive: '../../file'"},
		{"softlink-loop", []string{"tar"}, "a link can't lead to an ancestor directory"},
		{"softlink-uncle", []string{"zip", "tar", "tar.gz"}, "a link can't lead to an ancestor directory"},
		{"hardlink-tilde", []string{"tar", "tar.gz"}, "walking hardlink: illegal link path in archive: '~/../../../../../../../../../Users/Shared/sharedFile.txt'"},
	}

	uarchiver := Unarchiver{}
	for _, test := range tests {
		t.Run(test.testType, func(t *testing.T) {
			// Create temp directory
			tmpDir := t.TempDir()

			for _, archive := range test.archives {
				// Unarchive and make sure an error returns
				err := runUnarchive(t, uarchiver, test.testType+"."+archive, "zipslip", tmpDir)
				assert.Error(t, err)
				assert.Contains(t, err.Error(), test.errorSuffix)
			}
		})
	}
}

// With BypassInspection, links whose targets are outside the destination must be created as in the archive.
func TestUnarchiveBypassInspectionLinksOutsideDestination(t *testing.T) {
	tests := []struct {
		testType       string
		expectedTarget string
	}{
		{"softlink-abs", "/tmp/bla/file"},
		{"softlink-rel", "../../file"},
	}

	uarchiver := Unarchiver{BypassInspection: true}
	for _, test := range tests {
		for _, extension := range []string{"zip", "tar", "tar.gz"} {
			t.Run(test.testType+"."+extension, func(t *testing.T) {
				tmpDir := t.TempDir()
				assert.NoError(t, runUnarchive(t, uarchiver, test.testType+"."+extension, "zipslip", tmpDir))

				target, err := os.Readlink(filepath.Join(tmpDir, test.testType, test.testType))
				assert.NoError(t, err)
				// On Windows, os.Symlink stores the target with backslashes.
				assert.Equal(t, filepath.FromSlash(test.expectedTarget), target)
			})
		}
	}
}

func TestUnarchiveWithStripComponents(t *testing.T) {
	tests := []string{"zip", "tar", "tar.gz"}
	uarchiver := Unarchiver{}
	uarchiver.StripComponents = 1
	for _, extension := range tests {
		t.Run(extension, func(t *testing.T) {
			// Create temp directory
			tmpDir := t.TempDir()

			// Run unarchive on archive created on Unix
			err := runUnarchive(t, uarchiver, "strip-components."+extension, "archives", filepath.Join(tmpDir, "unix"))
			assert.NoError(t, err)
			assert.DirExists(t, filepath.Join(tmpDir, "unix", "nested_folder_1"))
			assert.DirExists(t, filepath.Join(tmpDir, "unix", "nested_folder_2"))

			// Run unarchive on archive created on Windows
			err = runUnarchive(t, uarchiver, "strip-components."+extension, "archives", filepath.Join(tmpDir, "win"))
			assert.NoError(t, err)
			assert.DirExists(t, filepath.Join(tmpDir, "win", "nested_folder_1"))
			assert.DirExists(t, filepath.Join(tmpDir, "win", "nested_folder_2"))
		})
	}
}

// Test unarchive file with a directory named "." in the root directory
func TestUnarchiveDotDir(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()

	// Run unarchive
	err := runUnarchive(t, Unarchiver{}, "dot-dir.tar.gz", "archives", tmpDir+string(os.PathSeparator))
	assert.NoError(t, err)
	assert.DirExists(t, filepath.Join(tmpDir, "dir"))
}

func runUnarchive(t *testing.T, uarchiver Unarchiver, archiveFileName, sourceDir, targetDir string) error {
	archivePath := filepath.Join("testdata", sourceDir, archiveFileName)
	assert.True(t, IsSupportedArchive(archivePath))
	return uarchiver.Unarchive(filepath.Join("testdata", sourceDir, archiveFileName), archiveFileName, targetDir)
}

// With BypassInspection, a hard link whose target is outside the destination is created too.
func TestUnarchiveBypassInspectionHardLinkOutsideDestination(t *testing.T) {
	tmpDir := t.TempDir()
	destination := filepath.Join(tmpDir, "dest")
	assert.NoError(t, os.Mkdir(destination, 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(tmpDir, "outside.txt"), []byte("outside"), 0644))
	archivePath := filepath.Join(tmpDir, "hardlink.tar")
	writeTar(t, archivePath, []*tar.Header{{Name: "h", Typeflag: tar.TypeLink, Linkname: "../outside.txt"}})

	uarchiver := Unarchiver{BypassInspection: true}
	assert.NoError(t, uarchiver.Unarchive(archivePath, "hardlink.tar", destination))
	content, err := os.ReadFile(filepath.Join(destination, "h"))
	assert.NoError(t, err)
	assert.Equal(t, "outside", string(content))
}

// With BypassInspection, a regular file entry with the name of an earlier hard link to an outside file replaces the
// link, and the outside file doesn't change. archiver decides this; the test fails if archiver changes it.
func TestUnarchiveBypassInspectionFileReplacesOutsideHardLink(t *testing.T) {
	tmpDir := t.TempDir()
	destination := filepath.Join(tmpDir, "dest")
	assert.NoError(t, os.Mkdir(destination, 0755))
	outsideFile := filepath.Join(tmpDir, "outside.txt")
	assert.NoError(t, os.WriteFile(outsideFile, []byte("outside"), 0644))
	archivePath := filepath.Join(tmpDir, "hardlink-then-file.tar")
	writeTar(t, archivePath, []*tar.Header{
		{Name: "h", Typeflag: tar.TypeLink, Linkname: "../outside.txt"},
		{Name: "h", Typeflag: tar.TypeReg, Mode: 0644, Size: int64(len("evil"))},
	})

	uarchiver := Unarchiver{BypassInspection: true}
	assert.NoError(t, uarchiver.Unarchive(archivePath, "hardlink-then-file.tar", destination))
	content, err := os.ReadFile(filepath.Join(destination, "h"))
	assert.NoError(t, err)
	assert.Equal(t, "evil", string(content))
	content, err = os.ReadFile(outsideFile)
	assert.NoError(t, err)
	assert.Equal(t, "outside", string(content))
}

// With BypassInspection, a link may point outside the destination, but nothing is written through it: the entry
// is skipped and Unarchive returns nil.
func TestUnarchiveBypassInspectionNoWriteThroughOutsideLink(t *testing.T) {
	tmpDir := t.TempDir()
	destination := filepath.Join(tmpDir, "dest")
	outsideDir := filepath.Join(tmpDir, "outside")
	assert.NoError(t, os.Mkdir(destination, 0755))
	assert.NoError(t, os.Mkdir(outsideDir, 0755))
	archivePath := filepath.Join(tmpDir, "write-through.tar")
	writeTar(t, archivePath, []*tar.Header{
		{Name: "link", Typeflag: tar.TypeSymlink, Linkname: outsideDir},
		{Name: "link/file", Typeflag: tar.TypeReg, Mode: 0644, Size: int64(len("evil"))},
	})

	uarchiver := Unarchiver{BypassInspection: true}
	assert.NoError(t, uarchiver.Unarchive(archivePath, "write-through.tar", destination))
	target, err := os.Readlink(filepath.Join(destination, "link"))
	assert.NoError(t, err)
	assert.Equal(t, outsideDir, target)
	assert.NoFileExists(t, filepath.Join(outsideDir, "file"))
}

// writeTar writes a tar archive with headers; a regular file's body is "evil", as long as its Size.
func writeTar(t *testing.T, archivePath string, headers []*tar.Header) {
	t.Helper()
	f, err := os.Create(archivePath)
	assert.NoError(t, err)
	tw := tar.NewWriter(f)
	for _, header := range headers {
		assert.NoError(t, tw.WriteHeader(header))
		if header.Typeflag == tar.TypeReg {
			_, err = tw.Write([]byte("evil"))
			assert.NoError(t, err)
		}
	}
	assert.NoError(t, tw.Close())
	assert.NoError(t, f.Close())
}
