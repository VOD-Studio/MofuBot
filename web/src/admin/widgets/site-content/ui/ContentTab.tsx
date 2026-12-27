import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { read } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Button } from "#admin/shared/ui/button.tsx";
import { Empty, Hint, Skeleton } from "#admin/shared/ui/display.tsx";
import { Text } from "#admin/shared/ui/field.tsx";
import { Icon } from "#admin/shared/ui/icon.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { date } from "#common/format.ts";
import { Added } from "./Added.tsx";

interface Hit {
	id: string;
	title: string;
	url: string;
	excerpt: string;
	updated_at: string;
}

export function ContentTab({ base }: { base: string }) {
	const [query, setQuery] = useState("");
	const [search, setSearch] = useState("");
	const { data, isPlaceholderData: stale } = useQuery({
		...read<{ hits: Hit[] }>(`${base}/search?q=${encodeURIComponent(search)}`),
		placeholderData: keepPreviousData,
	});
	return (
		<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem] 2xl:grid-cols-[minmax(0,1fr)_28rem]">
			<Column
				label="内容检索"
				className="gap-4"
				view={search}
				pin={
					<div className="flex flex-col gap-3">
						<form
							className="field flex items-center gap-2.5 py-1.75 pr-2 pl-4"
							onSubmit={(e) => {
								e.preventDefault();
								setSearch(query);
							}}
						>
							<Icon name="search" size={34} />
							<Text
								type="search"
								aria-label="检索内容"
								value={query}
								onChange={setQuery}
								placeholder="问一句，看它能翻到什么"
								className="h-11 bg-transparent px-0 shadow-none!"
							/>
							<Button type="submit" kind="primary" state={stale ? "busy" : ""}>
								检索
							</Button>
						</form>
						<Hint>{search ? `“${search}”翻到的内容，排在前面的更相关` : "最近更新的内容。这里能看到的，就是它能检索到的"}</Hint>
					</div>
				}
			>
				{!data && [0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-20 w-full rounded-3xl" />)}
				{data?.hits.length === 0 && <Empty>没有翻到相关的内容。</Empty>}
				<ul
					className={cn(
						"grid grid-cols-[repeat(auto-fill,minmax(min(100%,30rem),1fr))] gap-x-4 gap-y-1 transition-opacity",
						stale && "opacity-45",
					)}
				>
					{data?.hits.map((h) => (
						<li key={h.id} className="flex gap-4 rounded-3xl px-3 py-3.5">
							<Icon name="doc" size={44} />
							<div className="min-w-0 flex-1">
								<h2 className="wrap-anywhere font-cute text-lg/6.5">
									{h.url ? (
										<a href={h.url} target="_blank" rel="noreferrer" className="rounded-md hover:underline">
											{h.title}
										</a>
									) : (
										h.title
									)}
								</h2>
								<p className="wrap-anywhere line-clamp-2">{h.excerpt}</p>
								<p className="wrap-anywhere text-mut text-sm">
									{date(h.updated_at)}，{h.id}
								</p>
							</div>
						</li>
					))}
				</ul>
			</Column>
			<Column>
				<Added base={base} />
			</Column>
		</Columns>
	);
}
