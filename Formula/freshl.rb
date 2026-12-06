# Copyright © 2026 Michael Shields
# SPDX-License-Identifier: Apache-2.0

class Freshl < Formula
  desc "Modern ls replacement with git awareness"
  homepage "https://msrl.dev/freshl"
  url "https://github.com/shields/freshl/archive/refs/tags/v0.20261206.2.tar.gz"
  sha256 "4ffae906ed87afb8181b1a83847d41675750d61031fba9d8652711b8cc1d6005"
  license "Apache-2.0"

  depends_on "rust" => :build

  def install
    ENV["FRESHL_BUILD_VERSION"] = "#{version} (dcefe0fdc512549a6b1ddc9e7d6517bd7a41c3b6)"
    system "cargo", "install", *std_cargo_args
  end

  test do
    assert_equal "#{version} (dcefe0fdc512549a6b1ddc9e7d6517bd7a41c3b6)", shell_output("#{bin}/freshl --version").strip

    system "git", "init", "--quiet"
    (testpath/"a.txt").write "hello"
    assert_match(/\?\s+a\.txt/, shell_output(bin/"freshl"))
  end
end
