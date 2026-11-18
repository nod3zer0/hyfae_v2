// Focus mode's visibility rule (the nav filter's decision predicate):
// a disabled module's tab is hidden, and an unreadable registry fails
// OPEN so focus mode can never blind the app. The engine-side gate is
// proven by the real-engine test in module_registry_test.dart; this
// test pins the frontend decision over the same registry answers.
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/src/core/modules/active_modules_provider.dart';

void main() {
  test('a module absent from the registry is hidden', () {
    const ModuleVisibility v = ModuleVisibility(<String>{
      'post',
      'moderation',
      'profile',
      'identity',
    });
    expect(v.visible('wiki'), isFalse, reason: 'wiki disabled → tab hidden');
    expect(v.visible('bazaar'), isFalse);
    expect(v.visible('dm'), isFalse);
    expect(v.visible('post'), isTrue, reason: 'the microblog stands alone');
    expect(v.visible('profile'), isTrue);
  });

  test('an unreadable registry fails open — every tab shows', () {
    // The sentinel the provider emits when net.modules errored or the
    // payload shape was unexpected: fail-open, the pre-focus behavior.
    const ModuleVisibility v = ModuleVisibility(<String>{
      '__registry_unknown__',
    });
    expect(v.visible('wiki'), isTrue);
    expect(v.visible('bazaar'), isTrue);
    expect(v.visible('dm'), isTrue);
    expect(v.visible('post'), isTrue);
  });

  test('a full registry keeps every tab', () {
    const ModuleVisibility v = ModuleVisibility(<String>{
      'post',
      'wiki',
      'bazaar',
      'dm',
      'profile',
    });
    expect(v.visible('wiki'), isTrue);
    expect(v.visible('bazaar'), isTrue);
    expect(v.visible('dm'), isTrue);
  });
}
