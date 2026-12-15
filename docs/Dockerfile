# Build from the repository root. NeoShowcase extracts /public; `docker run -p 8080:80` serves the same site locally.
FROM node:26.15.0-trixie-slim@sha256:d1bc497dd8ceb2b022365a924f667bca16d1cfe64079911ede70f426a8346818 AS build
WORKDIR /src/docs
COPY docs/package.json docs/package-lock.json ./
RUN npm ci
COPY docs/ ./
RUN npm run build

FROM joseluisq/static-web-server:2.44.4@sha256:9816c7236b4ff2b591f0866870943efd56887803bf6fd4e7d7195790933b58d9
COPY --from=build /src/docs/.vitepress/dist /public
