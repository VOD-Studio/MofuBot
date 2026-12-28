/**
 * 地址里带着 ?plain 时用默认的样子打开后台。自己写的样式把保存按钮藏掉了，也能从这里进来改。
 */
export const plain = () => new URLSearchParams(location.search).has("plain");
