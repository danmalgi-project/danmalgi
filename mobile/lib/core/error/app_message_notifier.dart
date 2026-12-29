import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'app_message_notifier.g.dart';

@Riverpod(keepAlive: true)
class AppMessageNotifier extends _$AppMessageNotifier {
  @override
  String? build() => null;

  void show(String message) => state = message;

  @override
  bool updateShouldNotify(String? previous, String? next) => true;
}
