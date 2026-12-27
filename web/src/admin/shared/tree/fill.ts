import { createContext, type ReactNode, useContext } from "react";

/** 应用有自己的网页时，外面要放进界面里的东西 */
export interface Shell {
	/** 屏幕够宽时放在第一栏的最上面：返回、名字和标题 */
	lead: ReactNode;
	/** 窄屏时第一层的标题栏，进到里面一层时换成返回上一层的 */
	header: ReactNode;
	/** 窄屏时浮在第一层底部的，进到里面一层时没有 */
	bottom?: ReactNode;
}

/** 分栏要不要占满剩下的高度、每栏各滚各的。只对最外面一层有用 */
export const Fill = createContext<boolean | Shell>(false);
export const useFill = () => useContext(Fill);
