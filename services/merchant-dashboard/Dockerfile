# Stage 1: build the React app.
# Node is only needed to compile TypeScript and bundle assets.
# It never runs in production.
FROM node:22-alpine AS builder

WORKDIR /app
# Same layer-caching trick as the Go Dockerfiles: copy package files first,
# install deps (cached if unchanged), then copy source.
COPY package.json package-lock.json ./
RUN npm install
# Note: in a real CI/CD pipeline you'd use `npm ci` (clean install) for strict
# reproducibility — it fails if the lock file is out of sync. Here we use
# `npm install` because the lock file was generated on Windows and contains
# platform-specific optional deps that don't exist on Alpine Linux.

COPY . .
RUN npm run build
# Output: /app/dist/ — just HTML, JS, and CSS. No Node.js required to serve it.

# Stage 2: serve with Nginx.
# nginx:alpine is ~40MB. Compare to a Node.js server image: ~180MB.
# Nginx is also purpose-built for serving static files — it handles
# compression, caching headers, and high concurrency far better than
# a simple Node.js file server.
FROM nginx:alpine
COPY --from=builder /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
CMD ["nginx", "-g", "daemon off;"]
# "daemon off" keeps Nginx in the foreground. Docker expects the container's
# main process to stay running — if it exits, the container stops.
# Nginx by default forks to the background and the parent process exits,
# which would tell Docker the container is done.
