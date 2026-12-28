package main

import (
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/VOD-Studio/mofubot/internal/changelog"
)

type releasePlan struct {
	version string
	added   int
	notes   changelog.Batch
}

func prepare(root *os.Root) (string, error) {
	status, err := git("status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	if status != "" {
		return "", fmt.Errorf("请从干净的工作区整理待发布纸条")
	}
	base, err := commitNotes("HEAD")
	if err != nil {
		return "", err
	}
	work, err := workNotes(root)
	if err != nil {
		return "", err
	}
	if !base.equal(work) {
		return "", fmt.Errorf("工作区的历史版本或待发布纸条与 HEAD 不一致")
	}
	if len(base.pending) == 0 {
		return "", nil
	}
	var batch changelog.Batch
	if err := addNotes(&batch, base.pending, nil); err != nil {
		return "", err
	}
	version, err := changelog.NextRelease(maps.Keys(base.history), batch.Bump)
	if err != nil {
		return "", err
	}
	// 两边都只允许普通文件；整目录移动，不改写纸条，不留下半批。
	if err := root.Rename("changes", "changelog/"+version); err != nil {
		return "", err
	}
	return version + "\n", nil
}

func check(root *os.Root, ref string) (string, error) {
	baseCommit, err := resolveCommit(ref)
	if err != nil {
		return "", err
	}
	base, err := commitNotes(baseCommit)
	if err != nil {
		return "", err
	}
	work, err := workNotes(root)
	if err != nil {
		return "", err
	}
	plan, err := compareNotes(base, work)
	if err != nil {
		return "", err
	}
	head, err := resolveCommit("HEAD")
	if err != nil {
		return "", err
	}
	if head != baseCommit {
		committed, err := commitNotes(head)
		if err != nil {
			return "", err
		}
		if !committed.equal(work) {
			headPlan, err := compareNotes(base, committed)
			if err != nil {
				return "", fmt.Errorf("HEAD 中的更新记录：%w", err)
			}
			if headPlan.version != "" && headPlan.version != plan.version {
				return "", fmt.Errorf("不能用工作区改动掩盖 HEAD 中的归档")
			}
		}
	}
	if plan.version != "" {
		paths := []string{"--", ".", ":(exclude)changes", ":(exclude)changelog"}
		committed, err := git(append([]string{"diff", "--name-only", "--no-renames", "-z", baseCommit, head}, paths...)...)
		if err != nil {
			return "", err
		}
		local, err := git(append([]string{"status", "--porcelain=v1", "--no-renames", "-z", "--untracked-files=all"}, paths...)...)
		if err != nil {
			return "", err
		}
		if committed != "" || local != "" {
			return "", fmt.Errorf("发布归档不能包含其他改动")
		}
	}
	if err := checkCommits(baseCommit, plan); err != nil {
		return "", err
	}
	if plan.version == "" {
		return "", nil
	}
	return plan.version + "\n", nil
}

func compareNotes(base, work noteTree) (releasePlan, error) {
	for version, files := range base.history {
		other, ok := work.history[version]
		if !ok || !maps.Equal(files, other) {
			return releasePlan{}, fmt.Errorf("changelog/%s 已合并，不得改动历史版本", version)
		}
	}
	if len(work.history) == len(base.history) {
		for name, file := range base.pending {
			other, ok := work.pending[name]
			if !ok || file != other {
				return releasePlan{}, fmt.Errorf("changes/%s 已合并，不得改动或丢弃待发纸条", name)
			}
		}
		var added changelog.Batch
		if err := addNotes(&added, work.pending, base.pending); err != nil {
			return releasePlan{}, err
		}
		// 旧纸条参与全批升级冲突检查，但不能替本次的提交补说明。
		all := added
		if err := addNotes(&all, base.pending, nil); err != nil {
			return releasePlan{}, err
		}
		return releasePlan{added: len(work.pending) - len(base.pending), notes: added}, nil
	}
	if len(base.pending) == 0 {
		return releasePlan{}, fmt.Errorf("没有待发纸条可归档，功能变更请添加到 changes，不得预先编号")
	}
	if len(work.history) != len(base.history)+1 {
		return releasePlan{}, fmt.Errorf("一批待发纸条只能归档到一个版本")
	}
	if len(work.pending) != 0 {
		return releasePlan{}, fmt.Errorf("发布必须归档基线的全部待发纸条，不得留下或混入纸条")
	}
	var batch changelog.Batch
	if err := addNotes(&batch, base.pending, nil); err != nil {
		return releasePlan{}, err
	}
	want, err := changelog.NextRelease(maps.Keys(base.history), batch.Bump)
	if err != nil {
		return releasePlan{}, err
	}
	files, ok := work.history[want]
	if !ok {
		return releasePlan{}, fmt.Errorf("期望版本 %s，发布目录必须与待发纸条的升级方式一致", want)
	}
	if !maps.Equal(base.pending, files) {
		return releasePlan{}, fmt.Errorf("changelog/%s 必须原样且仅归档基线的全部待发纸条", want)
	}
	return releasePlan{version: want}, nil
}

func addNotes(batch *changelog.Batch, files, skip map[string]noteFile) error {
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if _, ok := skip[name]; !ok {
			if err := batch.Add(name, files[name].body); err != nil {
				return err
			}
		}
	}
	return nil
}
