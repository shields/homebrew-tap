# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261207.2.tar.gz"
  sha256 "e11c303c6f6823b0ae91fb8d307b6a2c5d6d3e5f089c9ea20d3a4cd69a5d943f"
  license "Apache-2.0"

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (aba210c075c09dfd7ca906a4b5acc828668bcae8)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (aba210c075c09dfd7ca906a4b5acc828668bcae8)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
