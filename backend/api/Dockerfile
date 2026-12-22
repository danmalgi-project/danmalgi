# 저장소 루트를 빌드 컨텍스트로 쓴다. proto 를 루트의 proto/, backend/proto/ 에서 읽기 때문이다.
#   docker build -f backend/api/Dockerfile -t danmalgi-backend:latest .
FROM eclipse-temurin:21-jdk-jammy AS builder

WORKDIR /app/backend/api

COPY backend/api/gradlew .
COPY backend/api/gradle gradle
COPY backend/api/build.gradle .
COPY backend/api/settings.gradle .

RUN ./gradlew dependencies --no-daemon -q

COPY proto /app/proto
COPY backend/proto /app/backend/proto
COPY backend/api/src src

RUN ./gradlew bootJar --no-daemon -x test


FROM eclipse-temurin:21-jre-jammy

WORKDIR /app

COPY --from=builder /app/backend/api/build/libs/*.jar app.jar

EXPOSE 8080

ENTRYPOINT ["java", "-jar", "app.jar"]
