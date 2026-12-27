// 插件的独立前端直接引用的脚本，地址是它的网页旁边的 mofubot/app.js。样式在 mofubot/app.css。
import "@fontsource-variable/fredoka/index.css";
import "@fontsource-variable/nunito/index.css";
import "@fontsource/zcool-kuaile/index.css";
import "./kit.css";

export { attach, connect, HostError } from "../../../sdk/typescript/src/app.ts";
