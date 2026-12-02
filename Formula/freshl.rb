# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261130.2.tar.gz"
  sha256 "1fc07627c865020e42efe569cfa99c7845a4096221b07442cd6fe4d9e28507e2"
  license "Apache-2.0"

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (33aea97499dba3f161c3c9524dc48b75aa4e9d57)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (33aea97499dba3f161c3c9524dc48b75aa4e9d57)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
