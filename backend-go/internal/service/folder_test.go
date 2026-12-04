package service

import (
	"reflect"
	"testing"

	"novel-backend-go/internal/model"
)

func TestFolderSubtreeIDs(t *testing.T) {
	parent := func(id int64) *int64 { return &id }
	tests := []struct {
		name    string
		folders []model.NovelFolder
		root    int64
		want    []int64
	}{
		{name: "empty folder", root: 1, want: []int64{1}},
		{name: "nested descendants exclude siblings", root: 1,
			folders: []model.NovelFolder{
				{ID: 4, ParentID: parent(2)},
				{ID: 1}, {ID: 2, ParentID: parent(1)},
				{ID: 3, ParentID: parent(1)}, {ID: 5},
				{ID: 6, ParentID: parent(5)},
			}, want: []int64{1, 2, 3, 4}},
		{name: "cycles are visited once", root: 1,
			folders: []model.NovelFolder{
				{ID: 1, ParentID: parent(2)},
				{ID: 2, ParentID: parent(1)},
			}, want: []int64{1, 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := folderSubtreeIDs(test.folders, test.root); !reflect.DeepEqual(got, test.want) {
				t.Fatalf("folderSubtreeIDs() = %v, want %v", got, test.want)
			}
		})
	}
}
