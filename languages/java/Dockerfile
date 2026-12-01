# A language is only an environment: the toolchain the agent develops with
# and the base the service is built and run on when graded. psts.language
# is how the task names it. Maven comes with it, as go and cargo come with
# their languages; Gradle or anything else is the agent's to install.
FROM maven:3-eclipse-temurin-25
LABEL psts.language="Java 25 (with Maven)"
# Dependency and compile caches, kept for a whole run (see languages/README.md).
LABEL psts.cache="/root/.m2"
RUN apt-get update \
 && apt-get install -y --no-install-recommends git curl ca-certificates \
 && rm -rf /var/lib/apt/lists/* \
 && java -version && mvn -v
WORKDIR /workspace
