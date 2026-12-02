# syntax=docker/dockerfile:1

FROM eclipse-temurin:17-jre AS runtime
WORKDIR /app

RUN groupadd --system --gid 10001 app \
    && useradd --system --uid 10001 --gid app app

USER 10001:10001

EXPOSE 9090

ENV JAVA_OPTS="-XX:MaxRAMPercentage=75.0 -Djava.security.egd=file:/dev/./urandom"

ENTRYPOINT ["sh", "-c", "exec java $JAVA_OPTS -jar app.jar"]

FROM maven:3.10.2-eclipse-temurin-17 AS build
WORKDIR /app
COPY . .
RUN mvn -B clean package -DskipTests

FROM runtime AS prebuilt
COPY --chown=app:app target/*.jar app.jar

FROM runtime AS standalone
COPY --from=build --chown=app:app /app/target/*.jar app.jar
