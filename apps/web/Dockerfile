# syntax=docker/dockerfile:1

FROM nginxinc/nginx-unprivileged:1.30.3-alpine AS runtime
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/ >/dev/null || exit 1

CMD ["nginx", "-g", "daemon off;"]

FROM node:26.15.1-trixie-slim AS build
WORKDIR /app

# React embeds REACT_APP_* variables at build time. Empty means same-origin:
# the browser calls /api on the host that serves the app, so the image can be
# deployed to any domain without rebuilding.
ARG REACT_APP_API_BASE_URL=
ENV REACT_APP_API_BASE_URL=${REACT_APP_API_BASE_URL}
ENV CI=false
ENV GENERATE_SOURCEMAP=false

COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund --legacy-peer-deps

COPY . .
RUN npm run build

FROM runtime AS prebuilt
COPY build /usr/share/nginx/html

FROM runtime AS standalone
COPY --from=build /app/build /usr/share/nginx/html
