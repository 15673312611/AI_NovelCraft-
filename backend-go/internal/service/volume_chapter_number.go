package service

// ResolveChapterInVolume uses the stable global number when available. Legacy
// outlines sometimes stored a global number in chapter_in_volume as well.
func ResolveChapterInVolume(globalChapter, chapterInVolume, volumeStart int) int {
	if volumeStart <= 0 {
		volumeStart = 1
	}
	if globalChapter > 0 {
		return globalChapter - volumeStart + 1
	}
	return chapterInVolume
}
