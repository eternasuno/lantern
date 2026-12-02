package domain

import "context"

type Folder struct {
	ID   string
	Name string
}

type FolderRepository interface {
	List(ctx context.Context) ([]Folder, error)
	Create(ctx context.Context, id string, name string) (Folder, error)
	Rename(ctx context.Context, id string, name string) error
	Delete(ctx context.Context, id string) error
}
