FROM node:26-alpine AS base
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --no-audit --no-fund
COPY src ./src

FROM base AS test
COPY pruebas ./pruebas
RUN npm test

FROM base
ENV NODE_ENV=production WA_DATOS=/datos
RUN mkdir /datos && chown node:node /datos
USER node
VOLUME /datos
EXPOSE 8790
CMD ["node", "src/servicio.js"]
