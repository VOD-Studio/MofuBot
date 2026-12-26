import { Link } from "@tanstack/react-router";
import type { CSSProperties, ReactNode } from "react";
import type { Place } from "../model/usePlaces.ts";

/** 去一个地方的设置 */
export const PlaceLink = ({
	place,
	...rest
}: {
	place: Pick<Place, "id" | "site" | "platform">;
	className?: string;
	style?: CSSProperties;
	children: ReactNode;
}) =>
	place.platform ? (
		<Link to="/channels/platform/$platform" params={{ platform: place.id }} {...rest} />
	) : (
		<Link to="/channels/site/$site/{-$tab}" params={{ site: place.site.id, tab: undefined }} {...rest} />
	);
