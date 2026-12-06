package file

import (
	"github.com/XingfenD/tag_file/internal/model"
	sharedrepo "github.com/XingfenD/tag_file/internal/repository/repo"
	"gorm.io/gorm"
)

type CreateOperation struct {
	repo *Repository
	file model.File
	cols []string
}

func (r *Repository) Create() *CreateOperation {
	return &CreateOperation{repo: r}
}

func (op *CreateOperation) SetPath(v string) *CreateOperation {
	op.cols = append(op.cols, "file_path")
	op.file.FilePath = v
	return op
}

func (op *CreateOperation) SetName(v string) *CreateOperation {
	op.cols = append(op.cols, "file_name")
	op.file.FileName = v
	return op
}

func (op *CreateOperation) SetSize(v int64) *CreateOperation {
	op.cols = append(op.cols, "file_size")
	op.file.FileSize = v
	return op
}

func (op *CreateOperation) SetType(v string) *CreateOperation {
	op.cols = append(op.cols, "file_type")
	op.file.FileType = v
	return op
}

func (op *CreateOperation) Exec() (*model.File, error) {
	if len(op.cols) > 0 {
		err := op.repo.db.Select(op.cols).Create(&op.file).Error
		return &op.file, err
	}
	err := op.repo.db.Create(&op.file).Error
	return &op.file, err
}

// batchSize keeps one statement under SQLite's bound-variable limit.
const batchSize = 100

func (r *Repository) CreateBatch(files []model.File) error {
	return r.db.CreateInBatches(&files, batchSize).Error
}

type UpdateOperation struct {
	repo *Repository
	file *model.File
	cols []string
}

func (r *Repository) Update(file *model.File) *UpdateOperation {
	return &UpdateOperation{repo: r, file: file}
}

func (op *UpdateOperation) SetFilePath(v string) *UpdateOperation {
	op.cols = append(op.cols, "file_path")
	op.file.FilePath = v
	return op
}

func (op *UpdateOperation) SetFileName(v string) *UpdateOperation {
	op.cols = append(op.cols, "file_name")
	op.file.FileName = v
	return op
}

func (op *UpdateOperation) SetTagDone(v bool) *UpdateOperation {
	op.cols = append(op.cols, "tag_done")
	op.file.TagDone = v
	return op
}

func (op *UpdateOperation) Exec() error {
	return sharedrepo.Update(op.repo.db, op.file, op.cols)
}

func (r *Repository) IncrementTagCnt(fileID uint, delta int) error {
	return r.db.Model(&model.File{}).Where("file_id = ?", fileID).
		UpdateColumn("tag_cnt", gorm.Expr("MAX(tag_cnt + ?, 0)", delta)).Error
}
