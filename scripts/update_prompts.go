package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	_ "github.com/go-sql-driver/mysql"
)

func main() {
	dsn := "root:root@tcp(127.0.0.1:3306)/ai_novel?charset=utf8mb4&parseTime=True&loc=Local"
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("connect failed: %v", err)
	}
	defer db.Close()

	mapping := []struct {
		id          int
		file        string
		name        string
		description string
	}{
		{1, "01_title_generator.md", "书名生成器", "提炼核心卖点与反差感，打造高点击率爆款书名"},
		{2, "02_synopsis_generator.md", "简介生成器", "黄金四幕抓人节奏，前三行牢牢锁定读者胃口"},
		{3, "03_cheat_system_generator.md", "金手指生成器", "构筑逆天外挂机制与正反馈升级链，爽感拉满"},
		{4, "04_outline_generator.md", "大纲生成器", "搭建长篇百万字主线骨架，规划分卷大决战与升级节奏"},
		{5, "05_golden_opening_generator.md", "黄金开篇生成器", "遵循网文前三章生死时速，高能冲突与立威兑现"},
		{6, "06_character_generator.md", "角色生成器", "塑造反差萌与性格张力，打造令人过目不忘的灵魂人设"},
		{7, "07_inspiration_spark_generator.md", "灵光一闪生成器", "打破常规套路预期，引爆意料之外的反转与破局剧情"},
		{8, "08_chapter_writing_generator.md", "正文生成器", "电影级分镜与紧凑行文节奏，爽点爆发与绝杀卡章"},
		{9, "09_general_writing_assistant.md", "通用写作助手", "白金主编级手术刀精修，把脉剧情病灶与去水增质"},
		{10, "10_detailed_outline_generator.md", "细纲生成器", "拆解单章电影分镜、冲突爆发点与章末追读钩子"},
		{11, "11_universal_naming_generator.md", "全能起名生成器", "契合玄幻/都市/诡异各题材语感，好念好记有逼格"},
		{12, "12_worldview_generator.md", "世界观设定生成器", "搭建底层资源争端、超凡力量晋升阶梯与世界暗面"},
		{13, "13_entry_setting_generator.md", "词条/设定生成器", "定制面板词条流、技能装备与变态级联动羁绊"},
		{14, "14_title_testing_evaluator.md", "书名测试", "从商业点击率与各平台调性问诊书名，重构爆款候选"},
		{15, "15_benchmark_brainstorm_generator.md", "对标脑洞", "拆解现象级作品底层情绪驱动，嫁接演化高概念新脑洞"},
		{16, "16_benchmark_title_generator.md", "对标书名", "逆向工程畅销标题句式，换入自身卖点实现差异化超越"},
		{17, "17_benchmark_synopsis_generator.md", "对标简介", "拓印爆款简介推背感节奏，重构商业转化力顶级简介"},
	}

	_, _ = db.Exec("ALTER TABLE ai_generator MODIFY COLUMN prompt MEDIUMTEXT")

	for _, item := range mapping {
		path := filepath.Join("..", "prompts", "generators", item.file)
		content, err := os.ReadFile(path)
		if err != nil {
			// fallback to current dir
			path = filepath.Join("prompts", "generators", item.file)
			content, err = os.ReadFile(path)
			if err != nil {
				log.Fatalf("failed to read %s: %v", path, err)
			}
		}

		res, err := db.Exec("UPDATE ai_generator SET prompt = ?, description = ? WHERE id = ?", string(content), item.description, item.id)
		if err != nil {
			log.Fatalf("failed to update id %d: %v", item.id, err)
		}
		affected, _ := res.RowsAffected()
		fmt.Printf("Updated ID %d (%s) with %d bytes, affected: %d\n", item.id, item.name, len(content), affected)
	}

	fmt.Println("All 17 prompts successfully updated to database!")
}
