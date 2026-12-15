package service

import (
	"gorm.io/gorm"

	"novel-backend-go/internal/config"
	"novel-backend-go/internal/store"
)

type Services struct {
	DB        *gorm.DB
	Config    *config.Config
	Schema    *store.SchemaInspector
	Auth      *AuthService
	Novel     *NovelService
	Chapter   *ChapterService
	Folder    *FolderService
	Document  *DocumentService
	Outline   *OutlineService
	Volume    *VolumeService
	Reference *ReferenceService
	History   *HistoryService
	Import    *ImportService
	AI        *AIService
	External  *ExternalAuthService
	Image          *ImageService
	Invite         *InviteService
	BookDissection *BookDissectionService
}

func NewServices(db *gorm.DB, cfg *config.Config) *Services {
	schema := store.NewSchemaInspector(db)
	history := NewHistoryService(db, schema)

	chapter := NewChapterService(db, schema, history)

	auth := NewAuthService(db, schema, cfg)
	ai := NewAIService(db, schema)
	reference := NewReferenceService(db, schema)

	return &Services{
		DB:             db,
		Config:         cfg,
		Schema:         schema,
		History:        history,
		Auth:           auth,
		Novel:          NewNovelService(db, schema),
		Chapter:        chapter,
		Folder:         NewFolderService(db, schema),
		Document:       NewDocumentService(db, schema, history),
		Outline:        NewOutlineService(db, schema),
		Volume:         NewVolumeService(db, schema),
		Reference:      reference,
		Import:         NewImportService(db, schema, chapter),
		AI:             ai,
		External:       NewExternalAuthService(db, schema, auth),
		Image:          NewImageService(db, schema, ai),
		Invite:         NewInviteService(db, schema),
		BookDissection: NewBookDissectionService(db, schema, ai, reference),
	}
}
