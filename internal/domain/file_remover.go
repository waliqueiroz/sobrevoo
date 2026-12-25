package domain

//go:generate go run go.uber.org/mock/mockgen -destination mockdomain/file_remover.go -package mockdomain . FileRemover

// FileRemover deletes a data file the tool itself wrote, when the user asks
// to delete it along with its registry entry ("geodata remove --delete-files"
// and "geodata clear --delete-files"). Which files may be deleted at all is
// the domain's rule (GeoDataSource.FileDeletion); this port only does the
// deleting. Implemented by internal/infra/outbound/fileremover.
type FileRemover interface {
	// Remove deletes the file at path. A file that is already gone is not
	// an error.
	Remove(path string) error
}
