# syntax=docker/dockerfile:1

FROM node:20-bookworm-slim AS build
WORKDIR /app

# React embeds REACT_APP_* variables at build time. The value must be the public
# URL of the backend/ingress, e.g. https://app.example.com (no trailing slash).
ARG REACT_APP_API_BASE_URL=https://app.example.com
ENV REACT_APP_API_BASE_URL=${REACT_APP_API_BASE_URL}
ENV CI=false
ENV GENERATE_SOURCEMAP=false

COPY package.json ./

# There is no package-lock.json in the repository, so npm ci cannot be used.
# --ignore-scripts keeps the image build from running package lifecycle hooks.
RUN npm install --no-audit --no-fund --legacy-peer-deps --ignore-scripts

COPY . .
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.27-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/build /usr/share/nginx/html

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/ >/dev/null || exit 1

CMD ["nginx", "-g", "daemon off;"]
