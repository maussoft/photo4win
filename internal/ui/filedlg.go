//go:build windows

package ui

import (
	"path/filepath"
	"strings"

	"github.com/rodrigocfd/windigo/co"
	"github.com/rodrigocfd/windigo/win"
	"github.com/rodrigocfd/windigo/x/cosh"
	"github.com/rodrigocfd/windigo/x/winsh"
)

// openFileDialog shows the Open dialog, in the folder of the current file.
// exts are the extensions of pictures.
func openFileDialog(owner win.HWND, current string, exts []string) (string, bool) {
	rel := win.NewOleReleaser()
	defer rel.Release()
	var dlg *winsh.IFileOpenDialog
	if err := win.CoCreateInstance(rel, &cosh.CLSID_FileOpenDialog, nil, co.CLSCTX_INPROC_SERVER, &dlg); err != nil {
		return "", false
	}
	opts, _ := dlg.GetOptions()
	dlg.SetOptions(opts | cosh.FOS_FORCEFILESYSTEM | cosh.FOS_FILEMUSTEXIST)
	dlg.SetFileTypes([]winsh.COMDLG_FILTERSPEC{
		{Name: "Pictures", Spec: "*" + strings.Join(exts, ";*")},
		{Name: "All Files (*.*)", Spec: "*.*"},
	})
	if current != "" {
		var folder *winsh.IShellItem
		if winsh.SHCreateItemFromParsingName(rel, filepath.Dir(current), &folder) == nil {
			dlg.SetFolder(folder)
		}
	}
	if ok, _ := dlg.Show(owner); !ok {
		return "", false
	}
	item, err := dlg.GetResult(rel)
	if err != nil {
		return "", false
	}
	path, err := item.GetDisplayName(cosh.SIGDN_FILESYSPATH)
	return path, err == nil && path != ""
}
