export const REPO = "https://github.com/VOD-Studio/MofuBot";

/** 部署用的一条命令 */
export const DOCKER = "docker run -d --name mofubot -p 8787:8787 \\\n  -v mofubot:/data \\\n  ghcr.io/vod-studio/mofubot:latest";
