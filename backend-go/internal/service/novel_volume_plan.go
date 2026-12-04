package service

import "fmt"

type NovelVolumeRange struct {
	Number int
	Start  int
	End    int
}

// Distribute every chapter exactly once, with any remainder in the early volumes.
func PlanNovelVolumes(total, volumes int) ([]NovelVolumeRange, error) {
	if total < 1 || volumes < 1 || volumes > total {
		return nil, fmt.Errorf("总章数和卷数须为正整数，且卷数不能超过总章数")
	}
	ranges := make([]NovelVolumeRange, 0, volumes)
	start := 1
	for number := 1; number <= volumes; number++ {
		count := total / volumes
		if number <= total%volumes {
			count++
		}
		ranges = append(ranges, NovelVolumeRange{Number: number, Start: start, End: start + count - 1})
		start += count
	}
	return ranges, nil
}
