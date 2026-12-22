# 저장소 루트를 빌드 컨텍스트로 쓴다. proto 를 루트의 proto/, backend/proto/ 에서 읽기 때문이다.
#   docker build -f backend/danmalgi_api/Dockerfile -t danmalgi-backend:latest .
FROM eclipse-temurin:21-jdk-jammy AS builder

WORKDIR /app/backend/danmalgi_api

COPY backend/danmalgi_api/gradlew .
COPY backend/danmalgi_api/gradle gradle
COPY backend/danmalgi_api/build.gradle .
COPY backend/danmalgi_api/settings.gradle .

RUN ./gradlew dependencies --no-daemon -q

COPY proto /app/proto
COPY backend/proto /app/backend/proto
COPY backend/danmalgi_api/src src

RUN ./gradlew bootJar --no-daemon -x test


FROM eclipse-temurin:21-jre-jammy

WORKDIR /app

COPY --from=builder /app/backend/danmalgi_api/build/libs/*.jar app.jar

EXPOSE 8080

ENTRYPOINT ["java", "-jar", "app.jar"]
