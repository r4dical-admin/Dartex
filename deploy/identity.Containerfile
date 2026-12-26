FROM docker.io/library/node:22-alpine
WORKDIR /lab
COPY package*.json ./
RUN npm ci --omit=dev --ignore-scripts
COPY identity.mjs .
USER node
CMD ["node","identity.mjs"]
