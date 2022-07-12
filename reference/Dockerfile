FROM public.ecr.aws/m5z5a5b2/languages/javascript:2021
ARG RELEASE=2022.1.5

WORKDIR /app

RUN \
  # download starter pack \
  wget https://github.com/EntelectChallenge/2022-Arctica/releases/download/$RELEASE/starter-pack.zip -O /tmp/starter-pack.zip && \
  # unzip starter pack \
  unzip /tmp/starter-pack.zip -d /tmp && \
  # move the relevant files into /app \
  mv /tmp/starter-pack/starter-bots/ReferenceBot/* /app && \
  # install the npm packages \
  npm ci \
  # remove unused starter pack files \
  rm -r /tmp/starter-pack /tmp/starter-pack.zip

ENTRYPOINT ["npm", "start"]

# vim: set ft=dockerfile:
