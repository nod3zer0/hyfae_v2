import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import '../theme/app_theme.dart';

/// Standardized error display utilities
///
/// Unifies error handling across simple toasts and complex error sheets
class ErrorHandler {
  /// Shows an error message to the user
  ///
  /// - Simple toast for basic errors
  /// - Complex sheet with copy button when allowCopy is true
  static void showError(
    BuildContext context,
    String message,
    Object error, {
    StackTrace? stackTrace,
    bool allowCopy = false,
  }) {
    if (!allowCopy) {
      // Simple error toast
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('$message: $error'),
          backgroundColor: HyfaeColors.red,
        ),
      );
      return;
    }

    // Complex error with copy button
    final errorMsg = 'Error: $error\nStack: $stackTrace';
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        duration: const Duration(seconds: 10),
        backgroundColor: HyfaeColors.red,
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('$message: $error'),
            const SizedBox(height: 4),
            TextButton.icon(
              onPressed: () {
                Clipboard.setData(ClipboardData(text: errorMsg));
                ScaffoldMessenger.of(context).showSnackBar(
                  const SnackBar(
                    content: Text('Error copied to clipboard'),
                  ),
                );
              },
              icon: const Icon(Icons.copy, size: 16, color: Colors.white),
              label: const Text(
                'Copy error',
                style: TextStyle(color: Colors.white),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
