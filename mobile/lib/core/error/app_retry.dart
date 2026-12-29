import 'package:danmalgi_mobile/core/error/app_exception.dart';

Duration? appRetry(int retryCount, Object error) {
  if (retryCount >= 1) return null;
  if (error is AppException && error.isTransient) {
    return const Duration(seconds: 1);
  }
  return null;
}
