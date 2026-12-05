# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261205.1.tar.gz"
  sha256 "5f7c9849cb2ce23fc5d840279ca2a26ffaedde68b80de727c910264115f73535"
  license "Apache-2.0"

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (a5d20c981834e8e7ae17f1c52105532438cd7268)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (a5d20c981834e8e7ae17f1c52105532438cd7268)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
