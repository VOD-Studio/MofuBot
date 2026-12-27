// 由 sdk/plugin/ui 的 `go test ./sdk/plugin/ui -update` 生成，不要手改。

import type { View } from "../src/ui.ts";

export const posters: View = {
	"title": "本周放送",
	"children": [
		{
			"type": "tabs",
			"id": "day",
			"param": "day",
			"value": "6",
			"items": [{ "value": "5", "label": "周五" }, { "value": "6", "label": "周六", "note": "8" }]
		},
		{
			"type": "grid",
			"id": "shows",
			"min": "poster",
			"gap": "m",
			"children": [
				{
					"type": "press",
					"id": "s400602",
					"label": "葬送的芙莉莲",
					"action": { "to": "/show/400602" },
					"children": [
						{ "type": "image", "src": "remote:https://img.example.com/400602.jpg", "alt": "", "ratio": "2:3" },
						{ "type": "text", "text": "葬送的芙莉莲", "style": "title", "lines": 2 },
						{ "type": "progress", "value": 0.57, "label": "看到 16 / 28" }
					]
				}
			]
		}
	]
};

export const reader: View = {
	"title": "阅读",
	"children": [
		{
			"type": "split",
			"id": "reader",
			"narrow": "drill",
			"active": 1,
			"panes": [
				{
					"title": "订阅",
					"width": "s",
					"children": [
						{
							"type": "tree",
							"id": "feeds",
							"param": "feed",
							"value": "all",
							"branches": [
								{ "key": "all", "text": "全部", "count": 12 },
								{ "key": "tech", "text": "技术", "open": true, "branches": [{ "key": "f1", "text": "网线日报" }] }
							]
						}
					]
				},
				{
					"width": "m",
					"children": [
						{
							"type": "row",
							"justify": "between",
							"children": [
								{ "type": "search", "id": "q", "param": "q", "placeholder": "找一篇" },
								{
									"type": "filter",
									"id": "state",
									"param": "state",
									"label": "状态",
									"value": "new",
									"options": [{ "value": "new", "label": "未读" }, { "value": "star", "label": "收藏" }]
								}
							]
						},
						{
							"type": "list",
							"id": "articles",
							"param": "article",
							"selected": "a3",
							"items": [
								{
									"key": "a3",
									"title": "一条海底电缆是怎么修好的",
									"text": "网线日报",
									"unread": true,
									"trail": [{ "type": "text", "text": "00:10", "style": "note" }],
									"menu": [{ "label": "标为已读", "action": { "do": "read", "args": { "id": "a3" } } }]
								}
							],
							"page": { "param": "after", "next": "a4" },
							"empty": [{ "type": "empty", "title": "都看完了" }]
						}
					]
				},
				{ "width": "fill", "children": [{ "type": "markdown", "id": "body", "text": "修理船到达断点之前……", "reading": true }] }
			]
		}
	]
};

export const sources: View = {
	"title": "订阅源",
	"children": [
		{ "type": "button", "id": "add", "label": "添加订阅源", "look": "primary", "action": { "open": "edit" } },
		{
			"type": "table",
			"id": "sources",
			"param": "sort",
			"columns": [{ "key": "name", "title": "名称", "sort": true }, { "key": "state", "title": "状态", "width": "s" }],
			"rows": [
				{
					"key": "f1",
					"cells": [{ "type": "text", "text": "网线日报" }, { "type": "tag", "text": "正常", "tone": "mint" }],
					"menu": [
						{
							"label": "删除",
							"danger": true,
							"action": {
								"do": "remove",
								"args": { "id": "f1" },
								"confirm": { "title": "删除“网线日报”？", "text": "42 篇文章会一起删掉。", "label": "删除", "danger": true }
							}
						}
					]
				}
			],
			"bulk": [{ "label": "重新抓取", "action": { "do": "refresh" } }]
		},
		{
			"type": "dialog",
			"id": "edit",
			"title": "添加订阅源",
			"children": [
				{
					"type": "form",
					"id": "source",
					"submit": { "do": "save" },
					"label": "保存",
					"children": [
						{ "type": "field", "key": "url", "kind": "text", "label": "地址", "required": true },
						{ "type": "field", "key": "login", "kind": "boolean", "label": "需要登录", "value": false },
						{ "type": "field", "key": "token", "kind": "secret", "label": "令牌", "when": { "key": "login", "in": [true] } }
					]
				}
			],
			"footer": [{ "type": "button", "id": "test", "label": "测试连接", "action": { "do": "test", "form": "source" } }]
		}
	]
};
