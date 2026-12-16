FROM node:20-bookworm-slim

ARG UPSTREAM_COMMIT=33900b02ee17389d39e830b4906d90ca61c54fd8

ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=3456 \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright \
    AUTOMATION_START_PAUSED=true

WORKDIR /opt
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates git curl ffmpeg fonts-liberation fonts-dejavu-core \
    && rm -rf /var/lib/apt/lists/*

RUN git init /opt/youtube-agent \
    && cd /opt/youtube-agent \
    && git remote add origin https://github.com/darkzOGx/youtube-automation-agent.git \
    && git fetch --depth 1 origin 33900b02ee17389d39e830b4906d90ca61c54fd8 \
    && git checkout --detach FETCH_HEAD \
    && sed -i "s/this.isEnabled = true;/this.isEnabled = process.env.AUTOMATION_START_PAUSED !== 'true';/" schedules/daily-automation.js \
    && grep -F "this.isEnabled = process.env.AUTOMATION_START_PAUSED !== 'true';" schedules/daily-automation.js \
    && npm ci --omit=dev \
    && npx playwright install chromium --with-deps \
    && mkdir -p data config logs uploads temp \
    && chown -R node:node /opt/youtube-agent /ms-playwright

WORKDIR /opt/youtube-agent
USER node
EXPOSE 3456
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD curl -fsS http://127.0.0.1:3456/health || exit 1
CMD ["node", "index.js"]
