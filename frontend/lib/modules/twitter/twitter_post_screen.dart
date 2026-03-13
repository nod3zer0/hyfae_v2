import 'package:flutter/material.dart';

class TwitterPostScreen extends StatelessWidget {
  const TwitterPostScreen({super.key, required this.postId});

  final String postId;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Post')),
      body: Center(child: Text('Thread for $postId')),
    );
  }
}
