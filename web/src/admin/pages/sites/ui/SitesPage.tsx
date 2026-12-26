import { Link } from "@tanstack/react-router";
import { type Site, siteName } from "#admin/entities/site/model/types.ts";
import { Connected } from "#admin/entities/site/ui/Connected.tsx";
import { useData } from "#admin/shared/api/query.ts";
import { cn } from "#admin/shared/lib/utils.ts";
import { Empty } from "#admin/shared/ui/display.tsx";
import { Die } from "#admin/shared/ui/icon.tsx";
import { Page } from "#admin/shared/ui/page.tsx";
import { Column, Columns } from "#admin/shared/ui/scroll.tsx";
import { TONES, toneAt } from "#admin/shared/ui/tone.ts";
import { number } from "#common/format.ts";
import { AddSite } from "./AddSite.tsx";
import { Start } from "./Start.tsx";

export function SitesPage() {
	const { sites } = useData<{ sites: Site[] }>("sites", () => 10_000);
	return (
		<Page title="网站">
			<Columns className="lg:grid-cols-[minmax(0,1fr)_22rem]">
				<Column className="gap-8">
					<Start sites={sites} />
					{sites.length === 0 ? (
						<Empty title="还没有网站">先生成一把密钥，填到网站的配置里，它会自己连过来。</Empty>
					) : (
						<ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,34rem),1fr))] gap-4">
							{sites.map((s, i) => (
								<li key={s.id} className="enter" style={{ "--i": i }}>
									<Link
										to="/sites/$site/{-$tab}"
										params={{ site: s.id }}
										className={cn(
											"group flex min-h-37 flex-wrap items-center gap-x-5.5 gap-y-3.5 rounded-[28px] px-6.5 py-5.5 transition-transform duration-400 ease-spring hover:-translate-y-1 hover:-rotate-[0.4deg]",
											TONES[s.online ? toneAt(i) : "off"],
										)}
									>
										<Die
											name={siteName(s)}
											size={66}
											className="-rotate-4 transition-transform duration-400 ease-spring group-hover:rotate-4 group-hover:scale-108"
										/>
										<span className="min-w-0 flex-1 basis-40">
											<span className="block truncate font-cute text-[25px]/8.5">{siteName(s)}</span>
											<span className="mt-2 block">
												<Connected site={s} />
											</span>
										</span>
										<dl className="flex gap-7">
											{(
												[
													["内容", s.documents],
													["功能", s.functions],
												] as const
											).map(([label, value]) => (
												<div key={label} className="flex min-w-14 flex-col-reverse">
													<dt className="text-mut text-sm">{label}</dt>
													<dd className="font-cute text-[25px]/8">{number(value)}</dd>
												</div>
											))}
										</dl>
									</Link>
								</li>
							))}
						</ul>
					)}
				</Column>
				<Column>
					<AddSite />
				</Column>
			</Columns>
		</Page>
	);
}
