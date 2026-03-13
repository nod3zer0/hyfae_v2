import 'package:flutter/material.dart';

class WikiRevisionScreen extends StatelessWidget {
  const WikiRevisionScreen({super.key, required this.articleId});

  final String articleId;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Revisions')),
      body: Center(child: Text('Revisions for $articleId')),
    );
  }
}
