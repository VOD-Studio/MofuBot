import { createContext, Fragment, type ReactNode, useContext } from "react";
import { ChartNode } from "./charts.tsx";
import {
	AvatarNode,
	BannerNode,
	GalleryNode,
	HeadingNode,
	IconNode,
	ImageNode,
	MarkdownNode,
	TagNode,
	TextNode,
} from "./content.tsx";
import { CalendarNode, ListNode, TableNode, TimelineNode, TreeNode } from "./data.tsx";
import { ButtonNode, FieldNode, FilterNode, FormNode, MenuNode, SearchNode, ToggleNode } from "./forms.tsx";
import {
	BreadcrumbsNode,
	ContainerNode,
	GridNode,
	LinkNode,
	PressNode,
	RowNode,
	SidebarNode,
	SplitNode,
	StackNode,
	TabsNode,
} from "./layout.tsx";
import { DialogNode, DrawerNode, PopoverNode } from "./overlays.tsx";
import { EmptyNode, FailedNode, JobNode, LoadingNode, ProgressNode, StatNode } from "./state.tsx";
import type { Node } from "./types.ts";

/** 分栏要不要占满剩下的高度、每栏各滚各的。只对最外面一层有用 */
export const Fill = createContext(false);
export const useFill = () => useContext(Fill);

function One({ node }: { node: Node }) {
	switch (node.type) {
		case "stack":
			return <StackNode {...node} />;
		case "row":
			return <RowNode {...node} />;
		case "grid":
			return <GridNode {...node} />;
		case "split":
			return <SplitNode {...node} />;
		case "sidebar":
			return <SidebarNode {...node} />;
		case "container":
			return <ContainerNode {...node} />;
		case "press":
			return <PressNode {...node} />;
		case "tabs":
			return <TabsNode {...node} />;
		case "breadcrumbs":
			return <BreadcrumbsNode {...node} />;
		case "link":
			return <LinkNode {...node} />;
		case "text":
			return <TextNode {...node} />;
		case "heading":
			return <HeadingNode {...node} />;
		case "markdown":
			return <MarkdownNode {...node} />;
		case "image":
			return <ImageNode {...node} />;
		case "gallery":
			return <GalleryNode {...node} />;
		case "banner":
			return <BannerNode {...node} />;
		case "avatar":
			return <AvatarNode {...node} />;
		case "icon":
			return <IconNode {...node} />;
		case "tag":
			return <TagNode {...node} />;
		case "list":
			return <ListNode {...node} />;
		case "table":
			return <TableNode {...node} />;
		case "tree":
			return <TreeNode {...node} />;
		case "timeline":
			return <TimelineNode {...node} />;
		case "calendar":
			return <CalendarNode {...node} />;
		case "chart":
			return <ChartNode {...node} />;
		case "stat":
			return <StatNode {...node} />;
		case "progress":
			return <ProgressNode {...node} />;
		case "form":
			return <FormNode {...node} />;
		case "field":
			// 字段名也叫 key，展开传的话会被 React 拿走
			return <FieldNode field={node} />;
		case "search":
			return <SearchNode {...node} />;
		case "filter":
			return <FilterNode {...node} />;
		case "button":
			return <ButtonNode {...node} />;
		case "toggle":
			return <ToggleNode {...node} />;
		case "menu":
			return <MenuNode {...node} />;
		case "dialog":
			return <DialogNode {...node} />;
		case "drawer":
			return <DrawerNode {...node} />;
		case "popover":
			return <PopoverNode {...node} />;
		case "empty":
			return <EmptyNode {...node} />;
		case "failed":
			return <FailedNode {...node} />;
		case "loading":
			return <LoadingNode {...node} />;
		case "job":
			return <JobNode {...node} />;
	}
}

/** 依次显示节点。有 id 的按 id 认，插入和移走时别的不会重来 */
export const Nodes = ({ nodes = [], wrap }: { nodes?: Node[]; wrap?: (node: Node, shown: ReactNode) => ReactNode }) =>
	nodes.map((node, i) => {
		const shown = <One node={node} />;
		return <Fragment key={("id" in node && node.id) || `${node.type}${i}`}>{wrap ? wrap(node, shown) : shown}</Fragment>;
	});
